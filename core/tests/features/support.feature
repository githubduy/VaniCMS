@support
Feature: Customer care (contact form, web chat and policy pages)

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed
    And the shop has the product "T-shirt" priced "199000" with sizes "S, M" and stock 5
    And the store is published

  Scenario: A contact message reaches the owner's inbox
    When a visitor sends the contact form with name "Minh" email "minh@example.com" phone "" and the message "Đơn của tôi chưa nhận được"
    Then I am redirected to "/ho-tro/lien-he?sent=1"
    And the owner's inbox shows "Đơn của tôi chưa nhận được"

  Scenario: A contact message needs a way to reply
    When a visitor sends the contact form with name "Minh" email "" phone "" and the message "Hỏi giá"
    Then the contact form is refused with "Please give an email or a phone number."

  Scenario: A robot that fills in the hidden field is refused
    When a robot fills in the hidden field of the contact form
    Then the webhook answers 400

  Scenario: The owner edits a policy page and the visitor reads it
    When the owner saves the policy page "returns" with the text "Đổi trong 7 ngày kể từ khi nhận hàng."
    Then the visitor reads the policy page "returns" and sees "Đổi trong 7 ngày"

  Scenario: The chat carries a line from the visitor and the owner's answer
    When the visitor writes "Shop có giao Hà Nội không?" in the chat
    And the owner answers "Có, giao trong 2 ngày." in the chat
    Then the visitor sees "Có, giao trong 2 ngày." in the chat

  Scenario: The chat button is on every public page
    Then the visitor's page "/shop" loads the chat widget
    And the chat widget script is served as JavaScript

  Scenario: A quote link from a product opens the contact form with the product as the subject
    Then GET "/ho-tro/lien-he?product=T-shirt" returns 200 containing "Quote request: T-shirt"
