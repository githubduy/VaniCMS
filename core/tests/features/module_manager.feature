@core @plugins @manager
Feature: Module Manager: what each plugin does, failures, installing from a zip and restarting

  Scenario: A plugin that fails to start shows its error, and the site still starts
    Given an empty data folder
    And VaniCMS starts with the sample plugins
    And setup is completed
    When I visit "/admin/plugins"
    Then the Module Manager row of "badproto" shows "Failed, stopped"
    And the Module Manager row of "badproto" shows "protocol 99"
    And the Module Manager row of "hooktest" shows "Running"

  Scenario: A plugin that crashes five times in a row stops, and the plugin that needs it waits at once
    Given an empty data folder
    And VaniCMS starts with the sample plugins
    And setup is completed
    And the shop has the product "T-shirt" priced "199000" with sizes "S, M" and stock 5
    And the store is published
    When the hook plugin crashes five times in a row
    And I visit "/admin/plugins"
    Then the Module Manager row of "hooktest" shows "crashed 5 times in a row"
    And the Module Manager shows that "companion" waits for "hooktest"
    When a visitor opens "/companion"
    Then the response status is 503

  Scenario: The owner restarts VaniCMS from the Module Manager
    Given an empty data folder
    And VaniCMS starts with the sample plugins
    And setup is completed
    When the owner asks to restart VaniCMS
    Then the response status is 200
    When the owner restarts VaniCMS from the Module Manager
    Then the response status is 200

  Scenario: A plugin switched off waits for the restart to stop
    Given an empty data folder
    And VaniCMS starts with the sample plugins
    And setup is completed
    When the owner switches off the plugin "hooktest" in the Module Manager
    And I visit "/admin/plugins"
    Then the Module Manager row of "hooktest" shows "Will stop after restart"

  Scenario: The owner installs a plugin from a zip and it runs after the restart
    Given an empty data folder
    And VaniCMS starts with the shop plugin in a new plugin folder
    And setup is completed
    When the owner installs the sample plugin "hooktest" from a zip
    Then the install is accepted for "hooktest"
    When I visit "/admin/plugins"
    Then the Module Manager row of "hooktest" shows "Will run after restart"
    And the Module Manager row of "hooktest" shows "Hook test"
    When VaniCMS restarts
    And I visit "/admin/plugins"
    Then the Module Manager row of "hooktest" shows "Running"

  Scenario: The Module Manager shows the last output of a plugin that fails to start
    Given an empty data folder
    And VaniCMS starts with the sample plugins
    And setup is completed
    When I visit "/admin/plugins"
    Then the Module Manager row of "badproto" shows "refuses to start on purpose"

  Scenario: The owner uninstalls a plugin that is switched off, after a restart
    Given an empty data folder
    And VaniCMS starts with the shop plugin in a new plugin folder
    And setup is completed
    When the owner installs the sample plugin "hooktest" from a zip
    Then the install is accepted for "hooktest"
    When the owner switches off the plugin "hooktest" in the Module Manager
    And VaniCMS restarts
    And I visit "/admin/plugins"
    Then the Module Manager row of "hooktest" shows "Turned off"
    When the owner uninstalls the plugin "hooktest"
    Then the plugin folder "hooktest" is gone
    When I visit "/admin/plugins"
    Then the Module Manager has no row for "hooktest"

  Scenario: A plugin that is running cannot be uninstalled
    Given an empty data folder
    And VaniCMS starts with the shop plugin in a new plugin folder
    And setup is completed
    When the owner tries to uninstall the plugin "shop"

  Scenario: An install is refused for a zip with the wrong layout, or for a plugin already installed
    Given an empty data folder
    And VaniCMS starts with the shop plugin in a new plugin folder
    And setup is completed
    When the owner uploads a zip with a file at its top level
    Then the install is refused with "plugins.install.layout"
    When the owner installs the sample plugin "shop" from a zip
    Then the install is refused with "plugins.install.exists"
