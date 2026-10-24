@core @mail
Feature: Email: mail server, test message and password reset

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed

  Scenario: The owner sets up the mail server and a test email arrives
    Given a mail server is running
    When the owner sets up the mail server with security "none"
    And the owner sends a test email
    Then within 10 seconds the mail server has a message to "owner@example.com" containing "Test email"

  Scenario: A test email is refused until the mail server is set up
    When the owner tries to send a test email
    Then the response status is 422
    And the editor shows "Set up the mail server first."

  Scenario: The mail password is kept encrypted
    Given a mail server is running
    When the owner sets up the mail server with security "none" and password "geheim-2026"
    Then the mail password is not stored in plain text "geheim-2026"

  Scenario: A visitor resets a forgotten password from the link in the email
    Given a mail server is running
    And the owner sets up the mail server with security "none"
    And the owner adds the user "Lan Editor" with email "editor@example.com" and role "editor" and password "editor pass 42"
    When a visitor asks to reset the password of "editor@example.com"
    Then the response status is 200
    And the editor shows "a reset link has been sent"
    And the reset link from the email to "editor@example.com" sets the password "new pass 2026"
    And a visitor logs in as "editor@example.com" with "new pass 2026" and gets 303
    And a visitor logs in as "editor@example.com" with "editor pass 42" and gets 401

  Scenario: A reset link works only once
    Given a mail server is running
    And the owner sets up the mail server with security "none"
    And the owner adds the user "Lan Editor" with email "editor@example.com" and role "editor" and password "editor pass 42"
    When a visitor asks to reset the password of "editor@example.com"
    And the reset link from the email to "editor@example.com" sets the password "new pass 2026"
    Then the reset link from the email to "editor@example.com" is refused

  Scenario: An expired reset link is refused
    Given a mail server is running
    And the owner sets up the mail server with security "none"
    And the owner adds the user "Lan Editor" with email "editor@example.com" and role "editor" and password "editor pass 42"
    When a visitor asks to reset the password of "editor@example.com"
    And the reset link of "editor@example.com" has expired
    Then the reset link from the email to "editor@example.com" is refused

  Scenario: An unknown address gets the same answer and no email
    Given a mail server is running
    When a visitor asks to reset the password of "nobody@example.com"
    Then the response status is 200
    And the editor shows "a reset link has been sent"
    And the mail server has no message to "nobody@example.com"

  Scenario: A reset page with a link that is not valid says so
    When I visit "/password/reset?token=nope"
    Then the response status is 400
    And the editor shows "This link is not valid or has expired."
